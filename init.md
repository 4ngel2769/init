This is init. a tui application script for customizing my linux experience post-install.

the menus should be minimal, not bloated or crowded. 

the script needs to have a TUI mode and CLI mode.
TUI mode is the visually closer to desktop interface with more of a desktop app interface (as per TUI).
CLI mode is the more minimal ui/ux variant that is closer to other installation scripts, visually close to things like opencode mini, antigravity cli, or other terminal applications that are minimal and centered around the bottom left corner.



- welcoming prompt (minimal)
something like "Welcome $user to the init setup. Press [Enter] to proceed.""
- platform prompt [ server / desktop / laptop ].
"What are we setting up?"
"[ server / desktop / laptop ]"
- lightweight script for OS detection with fallback on user input: script tried to detect what os/distro and package manager is being used. prompts user with detected os & package manager and "is this right?" [y]es/[n]o. if yes proceed to next step. if no list options and let user pick the right distro and pac-man.
- lightweight dependency check for things like: wget/curl, git, etc. and prompt user for auto installation with previous' step pac-man.
- first party software installation. display a list of apps the user can scroll thru and pick 



list of 3rd party optional apps / scripts from sources like github listed as:

> markdown anotated
> scrollable list
> 
> app name gets a different color based on what app it is

<app name> - [github.com/<user>/<repo>]

example:

flow(in light green) - [github.com/programmersd21/flow](https://github.com/programmersd21/flow) (in light grey) - tui network monitor (white)

keep separate lists for app tracking.
native package manager dependent (ex: fedora.extension), for each distro ensure that if the app is not in the default package manager, the script is able to add the missing repository/ppa/aur/etc. for each given distro.

3rd party packages are packages that come from sources outside the default distros' main installation flow such as github or individual curl-able installation scripts or downloadable .AppImages. 

keep them in a format that facilitates the addition of new 3rd party apps via installation script, github repo or executable, or appimage.


universal script controls/keybinds:
- space = select/deselect
- arrow up = move to next item in list up
- arrow down = move to next item in list down
- arrow left/right = move left/right on selectable items
- tab = change the focused list OR selectable items OR input area

general design rules:
- all interactible buttons are mouse friendly.
- all interactible lists are wheel scroll friendly.
- yes/no prompts will be displayed as such: "[y]es / [n]o". furthermore, any script prompt choices or primary buttons the user can interact with (exempting choices from lists such as the apps and items such as the horizontal platform choice picker) shall have their initial put between square brackets.
- for the yes/no prompt, the user can either start using the left and right arrows, which at that point will start highlighting the options, or directly press the y or n key which will trigger the action.
- all text between square brackets will be bolded.
- all bolded text will receive a slightly brighter variant of their existing color.
- when the user is shown or told to use a specifc [key] it shall always be put between square brackets and highlighted with a color that contrasts the terminal. 
- for a bright light mode terminal and dark mode, the highligted text's color must match the theme to have a good contrast.

animations & effects:
the init script will only use a few kinds of animations and effects:
- blinking. similar to the terminal cursor blink.
- action loading spinner. port from this repo: https://github.com/simeg/bash-cli-spinners  
- linear loading. from https://ascii.rest/progress-bar/
- more loaders to pick from: https://github.com/briandowns/spinner

ui elements:
- box frames. https://ascii.rest/box-frames/
- select. this uses a selectable via space key icon in front of a listed item and highlights the item. via space key the user can select the item which will change unselected item to selected and the icon changes from the empty circle "○" to the full circle "●".
- scrollable lists. the script should smartly calculate the size of the terminal. the maximum lines for the list shall be 15. at 12 the items start fading. via arrow down the user will scroll down. when the user's selector gets to 5 lines above the 15th the list starts vertically scrolling keeping the selector at -5 spots above the end. when the list reaches its bottom the list stops and the selector item is allowed to move down to the 15th spot. same applies when scrolling upwards. the top and bottom of the list are faded if more items go beyond the visible items.
- task lists. task lists are used to show the user the background/forward tasks completion status:
✔ Updating system
✔ Downloading [git,curl,wget]
○ Install software [brave,firefox,this,that,foo +12 more...]
○ Reboot system
- horizontal single choice picker (used for the platform picking process). this is a horizontal list used with arrow left/right to pick an item from a list of 2 or more. it can either have its elements like this: [ item / item ] or like this item / item (no brackets.) 

-- system should allow for customization of bracket type (if any) and the separator symbol (/ - | //, alt codes, icons.) 


color map for components:
- [key] highlight will be blurple.
- [y]es / [n]o prompt will have the yes in success and no in error.
- [c]ontinue will be lime.
- [b]ack will be light grey.
- any system iconography or decorative/utilitary characters (such as the slash "/" between yes/no prompts) and box frames shall be system-grey.
- listed items that are highlighted shall receive the default slectable color of light blue.
- listem items that are selected shall receive the default selected color of blue. their full circle icon shall receive the color sucess.


colors hex map:
blurple: #5151ff
purple: #af51ff
pink: #ff51f1
peach: #ff5193
orange: #ff6e51
red: #fc5e54
yellow: #ffe251
lime: #76ef61
light blue: #54d6fc
blue: #237bff

warning: #fc5e54
error: #fc5e54
success: #97ff51
info/notice: #68e8aa

darker-grey: #12151b
dark-grey: #20252e
grey: #3c414c
light-grey: #667083
lighter-grey: #828894
system-grey: #a6aeb8

black: #0c0e12
white: #e0deda


